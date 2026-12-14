package demo;

import java.nio.charset.StandardCharsets;

public class Main {
    public static void main(String[] args) throws Exception {
        System.out.println("dependency=" + Message.text());
        var resources = Main.class.getClassLoader().getResources("order.txt");
        while (resources.hasMoreElements()) {
            try (var stream = resources.nextElement().openStream()) {
                System.out.println(new String(stream.readAllBytes(), StandardCharsets.UTF_8).trim());
            }
        }
        System.out.println("java=" + Runtime.version().feature());
    }
}
